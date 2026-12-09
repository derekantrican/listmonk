package main

import (
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/idle"
	"github.com/labstack/echo/v4"
)

const (
	// idleDBConnMaxIdleTime is how long an unused database connection stays open while idle
	// gating is on. Open connections send TCP keepalives, which keep a sleeping host awake.
	idleDBConnMaxIdleTime = time.Minute

	// dbConnectTimeout bounds how long startup keeps retrying the database, which may itself be
	// waking up from sleep when the app starts.
	dbConnectTimeout = 2 * time.Minute
)

// initIdle turns on idle gating when `app.idle_timeout` is set: the campaign scanner stands down
// once nothing has used the app for that long and no campaign is running or scheduled, so a host
// such as Railway can put it to sleep.
func initIdle() {
	d := ko.Duration("app.idle_timeout")
	idle.Configure(d)
	if d > 0 {
		lo.Printf("idle gating on: the campaign scanner pauses %s after the last request when no campaign is running or scheduled", d)
	}
}

// idleMiddleware counts every HTTP request as activity.
func idleMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		idle.Touch()
		return next(c)
	}
}

// connectDB connects to the database, retrying for a while in case it is still starting or
// waking from sleep.
func connectDB(dsn string) *sqlx.DB {
	deadline := time.Now().Add(dbConnectTimeout)
	wait := time.Second
	for {
		db, err := sqlx.Connect("postgres", dsn)
		if err == nil {
			return db
		}
		if time.Now().After(deadline) {
			lo.Fatalf("error connecting to DB: %v", err)
		}
		lo.Printf("error connecting to DB, retrying in %s: %v", wait, err)
		time.Sleep(wait)
		wait = min(wait*2, 10*time.Second)
	}
}

// applyIdleDBSettings closes unused database connections while idle gating is on.
func applyIdleDBSettings(db *sqlx.DB) {
	if idle.Enabled() {
		db.SetConnMaxIdleTime(idleDBConnMaxIdleTime)
	}
}

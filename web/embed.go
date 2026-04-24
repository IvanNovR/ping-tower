package web

import _ "embed"

// IndexHTML contains redirect page to login screen.
//
//go:embed index.html
var IndexHTML []byte

// LoginHTML contains authentication UI.
//
//go:embed login.html
var LoginHTML []byte

// DashboardHTML contains user cabinet UI.
//
//go:embed dashboard.html
var DashboardHTML []byte

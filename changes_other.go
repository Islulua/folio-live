//go:build !linux

package main

import "github.com/rjeczalik/notify"

var changes = []notify.Event{notify.Write, notify.Create, notify.Remove, notify.Rename}

func ignoreCreate(e notify.EventInfo) bool { return false }

func writing(e notify.EventInfo) bool { return false }

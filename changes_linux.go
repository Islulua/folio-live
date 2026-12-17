package main

import "github.com/rjeczalik/notify"

var changes = []notify.Event{notify.InCloseWrite, notify.InMovedTo, notify.InMovedFrom, notify.InDelete, notify.InCreate}

func ignoreCreate(e notify.EventInfo) bool { return e.Event() == notify.InCreate }

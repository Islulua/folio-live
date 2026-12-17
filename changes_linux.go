package main

import "github.com/rjeczalik/notify"

var changes = []notify.Event{notify.InModify, notify.InCloseWrite, notify.InMovedTo, notify.InMovedFrom, notify.InDelete, notify.InCreate}

func ignoreCreate(e notify.EventInfo) bool { return e.Event() == notify.InCreate }

func writing(e notify.EventInfo) bool { return e.Event() == notify.InModify }

// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package apimethod

type Method struct {
	Name string
	Verb string
}

const (
	VerbGet    = "GET"
	VerbPost   = "POST"
	VerbDelete = "DELETE"
)

func Get(name string) Method  { return Method{Name: name, Verb: VerbGet} }
func Post(name string) Method { return Method{Name: name, Verb: VerbPost} }

var (
	GetStateInstance    = Get("getStateInstance")
	GetSettings         = Get("getSettings")
	ReceiveNotification = Get("receiveNotification")
	DeleteNotification  = Method{Name: "deleteNotification", Verb: VerbDelete}
	UploadFile          = Post("uploadFile")
)

const (
	SettingEnabled  = "yes"
	SettingDisabled = "no"
)

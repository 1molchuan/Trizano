//go:build windows

package acp

import (
	"context"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric             = 1
	antigravityWinCredTargetKey = "gemini:antigravity"
)

var (
	advapi32  = windows.NewLazySystemDLL("advapi32.dll")
	credReadW = advapi32.NewProc("CredReadW")
	credFree  = advapi32.NewProc("CredFree")
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func readAntigravityIdentity(_ context.Context) string {
	target, err := windows.UTF16PtrFromString(antigravityWinCredTargetKey)
	if err != nil {
		return ""
	}
	var cred *winCredential
	r1, _, callErr := credReadW.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r1 != 0 {
		defer credFree.Call(uintptr(unsafe.Pointer(cred)))
		if cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
			return ""
		}
		return parseAntigravityEmail(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize))
	}
	if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
		if raw, ferr := readAntigravityTokenFile(); ferr == nil {
			return parseAntigravityEmail(raw)
		}
	}
	return ""
}

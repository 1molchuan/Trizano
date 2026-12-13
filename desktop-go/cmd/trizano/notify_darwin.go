//go:build darwin

package main

import (
	"fmt"
	"log"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/app/notify"
)

// The client asks the system for what it may show, and to be allowed to show it.
func init() {
	notify.SystemPermission = querySystemPermission
	notify.RequestSystemPermission = func(done func(string)) { go func() { done(requestSystemPermission()) }() }
}

const (
	unAuthStatusNotDetermined = 0
	unAuthStatusDenied        = 1
	unAuthStatusAuthorized    = 2
	unAuthStatusProvisional   = 3
	unAuthStatusEphemeral     = 4

	// UNAuthorizationOptionBadge | UNAuthorizationOptionSound | UNAuthorizationOptionAlert.
	unAuthOptions = uintptr(1<<0 | 1<<1 | 1<<2)
)

var (
	unOnce                       sync.Once
	poolPushFn                   uintptr
	poolPopFn                    uintptr
	selCurrentNotificationCenter objc.SEL
	selGetNotificationSettings   objc.SEL
	selAuthorizationStatus       objc.SEL
	selRequestAuthorization      objc.SEL
	selLocalizedDescription      objc.SEL
	selUTF8String                objc.SEL
)

func initUserNotifications() {
	unOnce.Do(func() {
		libObjC, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			panic(fmt.Errorf("load libobjc: %w", err))
		}
		poolPushFn, err = purego.Dlsym(libObjC, "objc_autoreleasePoolPush")
		if err != nil {
			panic(err)
		}
		poolPopFn, err = purego.Dlsym(libObjC, "objc_autoreleasePoolPop")
		if err != nil {
			panic(err)
		}
		_, _ = purego.Dlopen("/System/Library/Frameworks/UserNotifications.framework/UserNotifications", purego.RTLD_GLOBAL|purego.RTLD_NOW)

		selCurrentNotificationCenter = objc.RegisterName("currentNotificationCenter")
		selGetNotificationSettings = objc.RegisterName("getNotificationSettingsWithCompletionHandler:")
		selAuthorizationStatus = objc.RegisterName("authorizationStatus")
		selRequestAuthorization = objc.RegisterName("requestAuthorizationWithOptions:completionHandler:")
		selLocalizedDescription = objc.RegisterName("localizedDescription")
		selUTF8String = objc.RegisterName("UTF8String")
	})
}

func withAutoreleasePool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(poolPushFn)
	defer purego.SyscallN(poolPopFn, pool)
	fn()
}

func mapAuthorizationStatus(status int) string {
	switch status {
	case unAuthStatusAuthorized, unAuthStatusProvisional, unAuthStatusEphemeral:
		return "granted"
	case unAuthStatusDenied:
		return "denied"
	default:
		return "default"
	}
}

func nsErrorMessage(nsErr objc.ID) string {
	desc := nsErr.Send(selLocalizedDescription)
	if desc == 0 {
		return ""
	}
	return objc.Send[string](desc, selUTF8String)
}

// querySystemPermission is what the system lets this app show: "granted",
// "denied" or "default" while it has not been asked.
func querySystemPermission() string {
	if !mygo.NotificationsSupported() {
		return "denied"
	}
	initUserNotifications()
	ch := make(chan string, 1)
	withAutoreleasePool(func() {
		center := objc.ID(objc.GetClass("UNUserNotificationCenter")).Send(selCurrentNotificationCenter)
		blk := objc.NewBlock(func(_ objc.Block, settings objc.ID) {
			ch <- mapAuthorizationStatus(int(settings.Send(selAuthorizationStatus)))
		})
		center.Send(selGetNotificationSettings, blk)
		blk.Release()
	})
	return <-ch
}

// requestSystemPermission asks the person to allow notifications and waits for
// the answer, which is "denied" too when the system could not ask.
func requestSystemPermission() string {
	if !mygo.NotificationsSupported() {
		return "denied"
	}
	initUserNotifications()
	ch := make(chan string, 1)
	withAutoreleasePool(func() {
		center := objc.ID(objc.GetClass("UNUserNotificationCenter")).Send(selCurrentNotificationCenter)
		blk := objc.NewBlock(func(_ objc.Block, granted bool, nsErr objc.ID) {
			if nsErr != 0 {
				var msg string
				withAutoreleasePool(func() { msg = nsErrorMessage(nsErr) })
				log.Printf("请求通知权限失败：%s", msg)
				ch <- "denied"
				return
			}
			if granted {
				ch <- "granted"
			} else {
				ch <- "denied"
			}
		})
		center.Send(selRequestAuthorization, unAuthOptions, blk)
		blk.Release()
	})
	return <-ch
}

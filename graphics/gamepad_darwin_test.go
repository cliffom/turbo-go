//go:build !ios

package graphics

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestGamepadBackGesture(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))

	// Use an isolated controller snapshot, never the player's device.
	pad := objc.ID(objc.GetClass("GCController")).Send(objc.RegisterName("controllerWithExtendedGamepad"))
	profile := pad.Send(objc.RegisterName("extendedGamepad"))
	responds := objc.RegisterName("respondsToSelector:")
	options := objc.RegisterName("buttonOptions")
	state := objc.RegisterName("preferredSystemGestureState")
	if profile.Send(responds, options) == 0 || profile.Send(options).Send(responds, state) == 0 {
		t.Skip("no configurable Options button on this macOS version")
	}
	back := profile.Send(options)
	menu := profile.Send(objc.RegisterName("buttonMenu"))
	const gcSystemGestureStateEnabled = 0
	back.Send(objc.RegisterName("setPreferredSystemGestureState:"), gcSystemGestureStateEnabled)
	before := menu.Send(state)
	disableBackGesture(pad)
	if back.Send(state) != gcSystemGestureStateDisabled {
		t.Fatal("Options still waits for system gestures")
	}
	if menu.Send(state) != before {
		t.Fatal("Menu gesture handling changed")
	}
}

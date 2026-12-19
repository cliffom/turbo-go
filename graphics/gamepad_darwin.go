//go:build !ios

package graphics

import (
	"runtime"

	"github.com/ebitengine/purego/objc"
)

// Ebitengine loads GameController but doesn't expose a GCController for a
// gamepad ID. Apply the app preference to the connected controllers together.
func configureBackButtons() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))

	pads := objc.ID(objc.GetClass("GCController")).Send(objc.RegisterName("controllers"))
	for i := range int(pads.Send(objc.RegisterName("count"))) {
		disableBackGesture(pads.Send(objc.RegisterName("objectAtIndex:"), i))
	}
}

// macOS can hold Back/Select (Options) while it waits for a long press.
// Leave Start (Menu) and all other system gestures alone.
const gcSystemGestureStateDisabled = 2

func disableBackGesture(pad objc.ID) {
	profile := pad.Send(objc.RegisterName("extendedGamepad"))
	responds := objc.RegisterName("respondsToSelector:")
	options := objc.RegisterName("buttonOptions")
	if profile.Send(responds, options) == 0 {
		return
	}
	button := profile.Send(options)
	setGesture := objc.RegisterName("setPreferredSystemGestureState:")
	if button.Send(responds, setGesture) != 0 {
		button.Send(setGesture, gcSystemGestureStateDisabled)
	}
}

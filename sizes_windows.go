package main

import "unsafe"

// The build fails if any of these stops matching what Windows expects.
var (
	_ = [1]int{}[unsafe.Sizeof(notifyIcon{})-976]
	_ = [1]int{}[unsafe.Sizeof(message{})-48]
	_ = [1]int{}[unsafe.Sizeof(wndClass{})-72]
	_ = [1]int{}[unsafe.Sizeof(paintStruct{})-72]
	_ = [1]int{}[unsafe.Sizeof(monitorInfo{})-40]
	_ = [1]int{}[unsafe.Sizeof(joyInfo{})-52]
	_ = [1]int{}[unsafe.Sizeof(memInfo{})-48]
)

package desktop

import "github.com/ebitengine/purego"

// mallocTrim is glibc's malloc_trim, which gives the system back the memory the
// C libraries (GTK, Pango, Cairo) freed and glibc keeps for later.
var mallocTrim, _ = purego.Dlsym(purego.RTLD_DEFAULT, "malloc_trim")

// trimNative gives glibc's free memory back.
func trimNative() {
	if mallocTrim != 0 {
		purego.SyscallN(mallocTrim, 0)
	}
}

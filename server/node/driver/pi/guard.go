package pi

import _ "embed"

// GuardScript is Trizano's bundled Pi permission guard extension, loaded via
// -e in ask and read-only modes.
//
//go:embed guard.js
var GuardScript []byte

// guardConfirmPrefix distinguishes confirmation requests emitted by Trizano's
// bundled guard extension from prompts sent by a user's own Pi extensions.
const guardConfirmPrefix = "[trizano:guard]"

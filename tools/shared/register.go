package shared

import "github.com/adarsh-kishore786/kintsugi/tools/cli"

func init() {
	cli.Register("bounds", "emit the limits", cmdBounds)
	cli.Register("version", "code hash, contract/bounds versions", cmdVersion)
}

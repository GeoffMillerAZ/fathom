package fixture

import sys "os"

func alias(os fake) {
	_ = sys.Getenv("ALIASED")
	_ = os.Getenv("NOT_OS")
}

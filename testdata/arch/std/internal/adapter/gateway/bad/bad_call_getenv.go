package bad

import "os"

var _ = os.Getenv("A") // want use of `os.Getenv` forbidden

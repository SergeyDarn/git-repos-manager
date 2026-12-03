package main

import (
	"charm.land/log/v2"
	"github.com/SergeyDarn/git-repos-manager/manager"
)

func main() {
	manager.Init(log.DebugLevel)
}

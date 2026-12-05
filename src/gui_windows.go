//go:build windows

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"	"syscall"
	"time"
	"unsafe"
)

// Native Win32 user interface of .Xboot.
// Everything is drawn by hand (GDI+ for smooth shapes, GDI for text) into an
// off-screen bitmap, so there are no stock controls and the look stays minimal.

func sysDLL(n string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(sysRoot(), "System32", n))
}

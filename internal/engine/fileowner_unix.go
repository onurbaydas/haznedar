package engine

import (
	"io/fs"
	"os"
	"syscall"
)

func ownerOf(st fs.FileInfo) [2]int {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return [2]int{int(s.Uid), int(s.Gid)}
	}
	return [2]int{}
}

func chownLike(path string, o [2]int) {
	_ = os.Lchown(path, o[0], o[1])
}

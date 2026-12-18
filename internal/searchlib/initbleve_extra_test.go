package searchlib

// initBleve err（只读路径）补测。

import (
	"testing"
)

func TestInitBleveErr(t *testing.T) {
	s := &Store{}
	// /proc 只读，bleve.New 失败 → Open 失败 → err
	if err := s.initBleve("/proc/mysearch-bleve-x"); err == nil {
		t.Error("只读路径应报错")
	}
}

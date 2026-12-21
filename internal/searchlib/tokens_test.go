package searchlib

import "testing"

// relTokens 分词行为：字母数字连写要拆开，否则 "RX590" 对不上正文里的 "RX 590"。
func TestRelTokensCompoundSplit(t *testing.T) {
	cases := []struct {
		in   string
		want []string // 必须包含
		drop []string // 必须不包含
	}{
		{"RX590 mining", []string{"rx", "590", "mining"}, nil},
		{"RX 590 mining", []string{"rx", "590", "mining"}, nil},
		{"gfx803 amdgpu", []string{"gfx", "803", "amdgpu"}, nil},
		{"bbr2 tcp", []string{"bbr", "tcp"}, nil},
	}
	for _, c := range cases {
		got := relTokens(c.in)
		for _, w := range c.want {
			if _, ok := got[w]; !ok {
				t.Errorf("relTokens(%q) 缺词 %q: %v", c.in, w, keys(got))
			}
		}
		for _, w := range c.drop {
			if _, ok := got[w]; ok {
				t.Errorf("relTokens(%q) 不应含 %q", c.in, w)
			}
		}
	}
	// 拆开后 "RX590" 与 "RX 590" 必须产生交集
	a, b := relTokens("RX590 driver"), relTokens("RX 590 driver")
	common := 0
	for w := range a {
		if _, ok := b[w]; ok {
			common++
		}
	}
	if common < 2 {
		t.Errorf("RX590 与 RX 590 应至少 2 个共同词，实际 %d（%v vs %v）", common, keys(a), keys(b))
	}
}

// 纯数字/单字符/停用词不应产生噪声词。
func TestRelTokensFilters(t *testing.T) {
	got := relTokens("a 7 the of")
	for _, bad := range []string{"a", "7", "the", "of"} {
		if _, ok := got[bad]; ok {
			t.Errorf("relTokens 不应保留 %q: %v", bad, keys(got))
		}
	}
}

// 中文按二元切分：多字串只出二元，单字串才出单字。
func TestRelTokensHan(t *testing.T) {
	got := relTokens("矿卡刷bios")
	if _, ok := got["矿卡"]; !ok {
		t.Errorf("中文应切二元: %v", keys(got))
	}
	if _, ok := got["卡刷"]; !ok {
		t.Errorf("中文应含第二个二元: %v", keys(got))
	}
	if _, ok := got["bios"]; !ok {
		t.Errorf("应保留 bios: %v", keys(got))
	}
	// 单字串才产生单字
	if _, ok := relTokens("矿")["矿"]; !ok {
		t.Errorf("单字串应保留单字")
	}
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

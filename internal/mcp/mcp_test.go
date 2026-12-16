package mcp

import "testing"

func TestToInt(t *testing.T) {
	if toInt(float64(7), 0) != 7 {
		t.Errorf("float64 应转 7")
	}
	if toInt(int(7), 0) != 0 {
		t.Errorf("int 类型断言失败应回退 default")
	}
	if toInt("x", 9) != 9 {
		t.Errorf("非 float64 应回退 default 9")
	}
	if toInt(float64(3.9), 0) != 3 {
		t.Errorf("应截断为 3")
	}
}

// querySchema 返回的 JSON 必须是合法 schema 且带工具描述。
func TestQuerySchemaValid(t *testing.T) {
	s := querySchema()
	if s["type"] != "object" {
		t.Errorf("schema type 应 object: %v", s)
	}
	props, ok := s["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties 应为 map: %v", s)
	}
	if _, ok := props["query"]; !ok {
		t.Errorf("schema 缺 query 属性")
	}
}

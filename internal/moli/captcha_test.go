package moli

import "testing"

// TestIsCaptchaPage 覆盖反爬验证页识别：强特征命中即判定，
// 弱特征需组合命中，正常结果页（含 "验证码" 字样正文）不得误判。
func TestIsCaptchaPage(t *testing.T) {
	cases := []struct {
		name string
		html string
		want bool
	}{
		{"空内容", "", false},
		{"正常结果页", `<div class="vrwrap"><h3><a href="/x">标题</a></h3></div>`, false},
		{"正常页提到验证码", `<article>本文介绍如何配置短信验证码，附代码示例。</article>`, false},
		{"正常页提到安全验证", `<p>登录时需要安全验证，这里是普通说明文字。</p>`, false},
		{"搜狗反爬验证码页", `<base href="/captcha/">SourceVerifyCode：43b4341c4142
			<p>此验证码用于确认这些请求是您的正常行为而不是自动程序发出的</p>
			<input id="seccodeInput">`, true},
		{"搜狗 antispider", `<script>location.href="http://www.sogou.com/antispider/";</script>`, true},
		{"360 访问异常页", `<title>访问异常页面</title><p>请输入验证码以便正常访问</p>
			<p>同IP短时间内大量发送请求，被服务器判断为异常IP</p>`, true},
		{"神马 x5 滑块", `<script>window._config_={"action":"captcha"};var x5secdata="abc";</script>`, true},
		{"Cloudflare challenge", `<script>window._cf_chl_jschl_tk__="x";</script>`, true},
		{"弱特征组合", `<div>向右滑动完成验证 verify you are human</div>`, true},
		{"单个弱特征不判定", `<div>向右滑动</div>`, false},
	}
	for _, c := range cases {
		if got := IsCaptchaPage(c.html); got != c.want {
			t.Errorf("%s: IsCaptchaPage = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestOriginOf 校验 origin 提取（清 cookie 按域隔离依赖它）。
func TestOriginOf(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"https://www.sogou.com/web?query=x", "https://www.sogou.com"},
		{"https://www.so.com/s?q=x", "https://www.so.com"},
		{"http://example.com:8080/a", "http://example.com:8080"},
		{"not a url", ""},
	}
	for _, c := range cases {
		if got := OriginOf(c.raw); got != c.want {
			t.Errorf("OriginOf(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

// TestRegistrableHost 校验主域提取：反爬验证页常跳到同主域的独立子域
// （www.so.com → qcaptcha.so.com），需要按主域匹配才能识别为同一站点的拦截页。
func TestRegistrableHost(t *testing.T) {
	cases := []struct{ host, want string }{
		{"www.so.com", "so.com"},
		{"qcaptcha.so.com", "so.com"},
		{"www.sogou.com", "sogou.com"},
		{"m.sm.cn", "sm.cn"},
		{"localhost", "localhost"},
		{"127.0.0.1", "127.0.0.1"},
	}
	for _, c := range cases {
		if got := registrableHost(c.host); got != c.want {
			t.Errorf("registrableHost(%q) = %q, want %q", c.host, got, c.want)
		}
	}
}

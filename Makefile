.PHONY: spec-serve spec-build spec-check site-serve

# 伴生研发黑板（1314 端口，与对外站 1313 错开，可双站同开）
spec-serve:
	cd spec && HUGO_MODULE_WORKSPACE=off GOWORK=off HUGO_CACHEDIR="$(CURDIR)/spec/.hugo_cache" hugo server -D --port 1314 --bind 127.0.0.1 --disableFastRender

# 零警告严格构建（含 llms.txt 与离线搜索索引）
spec-build:
	cd spec && HUGO_MODULE_WORKSPACE=off GOWORK=off HUGO_CACHEDIR="$(CURDIR)/spec/.hugo_cache" hugo --cleanDestinationDir --gc --printPathWarnings --panicOnWarning --baseURL "http://127.0.0.1:1314/"

# 确定性门禁校验：验证首页正文非空、5 栏页面、llms.txt、离线搜索索引与对外站零污染
spec-check: spec-build
	@test -s spec/public/index.html || { echo "FAIL: missing spec/public/index.html"; exit 1; }
	@grep -q "五块核心黑板" spec/public/index.html || { echo "FAIL: homepage missing main content"; exit 1; }
	@! grep -q '<div class="td-landing-landing" data-td-landing></div>' spec/public/index.html || { echo "FAIL: homepage rendered empty landing div"; exit 1; }
	@test -s spec/public/llms.txt || { echo "FAIL: missing spec/public/llms.txt"; exit 1; }
	@for s in roadmap specs adr issues verifications; do \
		test -s "spec/public/$$s/index.html" || { echo "FAIL: missing $$s/index.html"; exit 1; }; \
		grep -q "/$$s/index.md)" spec/public/llms.txt || { echo "FAIL: llms.txt missing /$$s/index.md)"; exit 1; }; \
	done
	@ls spec/public/offline-search-index*.json >/dev/null 2>&1 || { echo "FAIL: missing offline search index"; exit 1; }
	@echo "PASS: spec/ Oink site, homepage content, 5 sections, llms.txt & offline search verified."

# 对外用户站本地预览（1313 端口）
site-serve:
	cd site && HUGO_MODULE_WORKSPACE=off GOWORK=off hugo server --port 1313 --bind 127.0.0.1

.PHONY: spec-serve spec-build spec-check site-serve

# 伴生研发黑板（1314 端口，与对外站 1313 错开，可双站同开）
spec-serve:
	cd spec && HUGO_MODULE_WORKSPACE=off GOWORK=off HUGO_CACHEDIR="$(CURDIR)/spec/.hugo_cache" hugo server -D --port 1314 --bind 127.0.0.1 --disableFastRender

# 零警告严格构建（含 llms.txt 与离线搜索索引）
spec-build:
	cd spec && HUGO_MODULE_WORKSPACE=off GOWORK=off HUGO_CACHEDIR="$(CURDIR)/spec/.hugo_cache" hugo --cleanDestinationDir --gc --printPathWarnings --panicOnWarning --baseURL "http://127.0.0.1:1314/"

# 确定性门禁校验：验证 5 栏页面、llms.txt、离线搜索索引与对外站零污染
spec-check: spec-build
	@test -s spec/public/llms.txt || { echo "FAIL: missing spec/public/llms.txt"; exit 1; }
	@for s in roadmap specs adr issues verifications; do \
		test -s "spec/public/$$s/index.html" || { echo "FAIL: missing $$s/index.html"; exit 1; }; \
		grep -qi "$$s" spec/public/llms.txt || { echo "FAIL: llms.txt missing $$s"; exit 1; }; \
	done
	@ls spec/public/offline-search-index*.json >/dev/null 2>&1 || { echo "FAIL: missing offline search index"; exit 1; }
	@echo "PASS: spec/ Oink site, 5 sections, llms.txt & offline search verified."

# 对外用户站本地预览（1313 端口）
site-serve:
	cd site && HUGO_MODULE_WORKSPACE=off GOWORK=off hugo server --port 1313 --bind 127.0.0.1

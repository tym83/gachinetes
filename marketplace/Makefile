# The Gachinetes catalog for Cozystack. See README.md.
COZYPKG ?= cozypkg

.PHONY: check validate gen site lab-test

check:            ## the catalog's own checks, mistakes included
	python3 tools/check.py
	python3 tools/check-injection.py --values '{"cluster":"c"}' repos/*/packages/apps/*/
	shellcheck --severity=warning tools/*.sh tests/*.sh scheduler/*.sh labs/*.sh labs/tests/*.sh repos/gachinetes/packages/apps/gachinetes/files/bootstrap.sh

validate:         ## Cozystack's validator
	$(COZYPKG) validate repos/gachinetes

gen:              ## catalog entries from the charts
	python3 tools/gen-appdefs.py repos/gachinetes/packages/system/gachinetes-rd

site:             ## handbook and labs, in _output/site
	labs/build.sh all

lab-test: site    ## every lab solved, and solved wrongly, in a browser
	labs/tests/run.sh

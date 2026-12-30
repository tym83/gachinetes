# The Gachinetes catalog for Cozystack. See README.md.
COZYPKG ?= cozypkg

.PHONY: check validate gen test site lab-test

check:            ## the catalog's own checks, mistakes included
	python3 tools/check.py

validate:         ## Cozystack's validator
	$(COZYPKG) validate repos/gachinetes

gen:              ## catalog entries from the charts
	python3 tools/gen-appdefs.py repos/gachinetes/packages/system/gachinetes-rd

test:             ## the scripts that run on a node
	python3 -m unittest discover -s tests

site:             ## handbook and labs, in _output/site
	labs/build.sh all

lab-test: site    ## every lab solved, and solved wrongly, in a browser
	labs/tests/run.sh

include mk/common.mk
-include mk/absent.mk

all: common
	@./scripts/a.sh
	-bash scripts/b.sh
	echo ./scripts/never.sh # ./scripts/never.sh
	$(MAKE) -C sub
	+$(MAKE) -f tools/extra.mk extra

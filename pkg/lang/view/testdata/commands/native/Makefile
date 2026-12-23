X := 1
.PHONY: all clean ghost
all: out.txt
	@echo all
clean::
	@echo one
clean::
	@echo two
out.txt:
	@echo out
%.o: %.c
	@echo cc
include rules.mk
all: EXTRA := 1

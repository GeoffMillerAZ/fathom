import logging
import logging as log
from logging import getLogger
from logging import getLogger as gl

a = logging.getLogger("app")
b = logging.getLogger(__name__)
c = logging.getLogger(name="app.named")
d = log.getLogger("app.alias")
e = getLogger("app.imported")
f = gl("app.renamed")
g = logging.getLogger()
h = getLogger(f"app.{a}")
maker = logging.getLogger


def shadowed(logging):
    return logging.getLogger("not-this")


def spread(args, kwargs):
    logging.getLogger(*args)
    logging.getLogger(**kwargs)
    logging.Logger("nor-this")
    return logging.root.getChild("nor-that")

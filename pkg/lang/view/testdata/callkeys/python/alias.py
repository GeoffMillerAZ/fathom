import os as system
from os import environ, getenv
from os import environ as env


def read(key):
    system.getenv("ONE")
    getenv("TWO")
    getenv(key)
    environ["THREE"]
    environ.get("FOUR", "")
    env.get("FIVE")
    env[key]
    env["SIX"] = key
    return {**env}


def local():
    import os

    return os.getenv("SEVEN")

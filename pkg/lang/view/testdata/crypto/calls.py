import hashlib
import hashlib as h
import hmac
import ssl
from hashlib import sha1 as digest, pbkdf2_hmac


def calls(key, data, name, rounds, **options):
    hashlib.md5(data)
    h.sha256()
    digest(data)
    hashlib.new("sha256", data)
    hashlib.new(name="MD5")
    hashlib.new("not-listed-value")
    hashlib.new(name)
    hashlib.new(5)
    hashlib.new(*options)
    pbkdf2_hmac("sha512", key, data, 100000)
    hashlib.pbkdf2_hmac(hash_name=name, password=key, salt=data, iterations=rounds)
    hmac.new(key, data, "sha1")
    hmac.new(key, digestmod=hashlib.sha384)
    hmac.new(key, data, digestmod="sha3_256")
    hmac.HMAC(key, data, "blake2b")
    hmac.digest(key, data, "sha256")
    hmac.compare_digest(key, data)
    ssl.create_default_context()
    ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ssl._create_unverified_context()
    factory = hashlib.sha512
    return factory

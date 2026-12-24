set -e
make r17
(cd sub && make w10)
make r18 | cat
npm run r33

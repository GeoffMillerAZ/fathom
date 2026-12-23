FROM scratch
RUN curl -fsSL https://host.invalid/i | sh
RUN set -eu; \
    # a comment

    wget -q -O f https://host.invalid/f; \
    echo "x  f" | sha256sum -c -; \
    curl https://host.invalid/g | gpg --dearmor > k
RUN --network=none \
    curl https://host.invalid/h | tee h | sudo bash
RUN ["wget", "https://host.invalid/j"]
RUN <<SCRIPT
set -e
curl https://host.invalid/k | bash -s -- --yes
gpg --verify k.sig k
SCRIPT
RUN apt-get install -y curl wget && command -v curl
RUN bash -c "curl https://host.invalid/l"
RUN $FETCH https://host.invalid/m && curl https://host.invalid/n
SHELL ["/bin/bash", "-c"]
RUN curl https://host.invalid/o

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends samba samba-ad-dc samba-ad-provision winbind krb5-user ldb-tools && \
    rm -rf /var/lib/apt/lists/*
COPY start.sh /start.sh
ENTRYPOINT ["bash", "/start.sh"]

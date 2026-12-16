# Host image: load generators, metric tools and sshd (controller connects over the mgmt network).
# wrk2 and the OSU Micro-Benchmarks are built from source in a separate stage.
FROM ubuntu:26.04 AS build
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        build-essential patch ca-certificates curl libssl-dev zlib1g-dev mpich libmpich-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
# The bundled LuaJIT 2.0.3 writes a corrupt ELF string table with `luajit -b ... x.o` and drops the last letter of the
# module name ("wr"), so `require "wrk"` panics at start. The patch emits C source instead and compiles it.
COPY wrk2-bytecode.patch /src/
RUN curl -fsSL https://github.com/giltene/wrk2/archive/refs/heads/master.tar.gz | tar xz \
    && patch -d wrk2-master -p1 < wrk2-bytecode.patch \
    && make -C wrk2-master -j"$(nproc)" \
    && install -m 0755 wrk2-master/wrk /usr/local/bin/wrk2
RUN curl -fsSL https://mvapich.cse.ohio-state.edu/download/mvapich/osu-micro-benchmarks-7.4.tar.gz | tar xz \
    && cd osu-micro-benchmarks-7.4 \
    && ./configure CC=mpicc CXX=mpicxx --prefix=/opt/osu >/dev/null \
    && make -j"$(nproc)" >/dev/null && make install >/dev/null

FROM ubuntu:26.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        iperf3 netperf sockperf sysstat iproute2 ethtool iputils-ping traceroute procps \
        stress-ng nginx mpich \
        openssh-server openssh-client ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /run/sshd /root/.ssh \
    # authorized_keys is bind-mounted from the controller user, so StrictModes would reject it
    && printf 'PermitRootLogin prohibit-password\nPasswordAuthentication no\nStrictModes no\n' \
        > /etc/ssh/sshd_config.d/10-netbench.conf \
    # MPI (hydra) starts remote ranks over ssh between the hosts, with the testbed key bind-mounted as /root/.ssh/id_ed25519
    && printf 'Host *\n  StrictHostKeyChecking no\n  UserKnownHostsFile /dev/null\n  LogLevel ERROR\n' > /root/.ssh/config \
    && chmod 600 /root/.ssh/config
COPY --from=build /usr/local/bin/wrk2 /usr/local/bin/wrk2
COPY --from=build /opt/osu /opt/osu
# nginx: 2 KB static answer on :8080 (the size of a partition/aggregate response in DCTCP, docs/traffic-profiles.md)
COPY nginx.conf /etc/nginx/nginx.conf
RUN mkdir -p /srv/www && head -c 2048 /dev/zero | tr '\0' 'x' > /srv/www/r2k
ENV PATH=/opt/osu/libexec/osu-micro-benchmarks/mpi/pt2pt:/opt/osu/libexec/osu-micro-benchmarks/mpi/collective:$PATH
CMD ["/usr/sbin/sshd", "-D", "-e"]

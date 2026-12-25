# The machine Kamal deploys to: a Docker daemon you can ssh into as root.
FROM docker:29-dind
RUN apk add --no-cache openssh-server \
 && ssh-keygen -A \
 && sed -i 's/^root:!/root:*/' /etc/shadow \
 && printf '%s\n' \
    'PermitRootLogin prohibit-password' \
    'StrictModes no' \
    'AllowTcpForwarding yes' \
    'SetEnv PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin' \
    > /etc/ssh/sshd_config.d/lab.conf
CMD ["sh", "-c", "/usr/sbin/sshd && exec dockerd-entrypoint.sh"]

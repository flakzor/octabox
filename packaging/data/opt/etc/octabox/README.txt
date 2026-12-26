Octabox stores profiles and settings in this directory:
  settings.json   web UI, SOCKS5, TUN, log and core settings
  profiles.json   proxy profiles (keep private)
  config.json     generated sing-box configuration (do not edit)
  password.hash   salted password hash, owner-only

Create the password on first opening the web UI in a trusted LAN.
Change the password in Settings; to recover a forgotten password use SSH:
  /opt/sbin/octabox -set-password
Web UI: http://<router-LAN-ip>:9090/
Only direct clients with private addresses connecting to private router addresses
and loopback are allowed. Restrict port 9090 on WAN and untrusted networks. Block WAN access to port 9090 at the router firewall. HTTP is not TLS.
Service: /opt/etc/init.d/S99octabox {start|stop|restart|status}
Remove while retaining user data: opkg remove octabox
Full removal: Settings > Удаление панели (requires confirmation).
On failure inspect /opt/var/log/octabox-uninstall-error.log.

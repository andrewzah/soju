# Setting up Apache as a proxy to soju

You can configure Apache HTTP Server as a proxy to soju to handle public http/tls connections.
This way we don't need to expose soju's HTTP listening socket publicly and relieve it from handling TLS
for the web client (gamja) and file uploads. One benefit of this approach is that soju doesn't need to
be hooked into certbot, nor does it need to be reloaded when certificates are updated.

In this example, Apache will also handle serving static files for gamja, from the `/srv/gamja` directory.

**Note:** different Linux distributions use different paths/layouts for Apache's configuration
(e.g. Debian/Ubuntu's `sites-available`/`sites-enabled` with `a2ensite`, vs. a single `httpd.conf`
on other distros). Please refer to your OS documentation to learn how to configure Apache, and where
its config files are located. This example uses the Debian/Ubuntu layout.

Required modules:
```
a2enmod proxy proxy_http proxy_wstunnel rewrite headers
```

## http server: websocket proxying

First, configure Soju to listen for websocket on the `/run/soju/http.sock` unix domain socket:
```
…
listen http+unix:///run/soju/http.sock
…
```

Then configure Apache to proxy all http traffic for the `/socket` and `/uploads` prefixes to that
unix domain socket, using `ProxyPass`/`ProxyPassReverse` with `mod_proxy`'s Unix-socket syntax.
It is important to set `LimitRequestBody 0` (unlimited) to enable large uploads from users.

```
# /etc/apache2/sites-available/soju.conf
<VirtualHost *:80>
  ServerName chat.example.com
  DocumentRoot /srv/gamja/

  ProxyPreserveHost On
  ProxyRequests Off

  # Prevent clients from spoofing this header, which takes precedence over X-Forwarded-*
  RequestHeader unset Forwarded
  RequestHeader set X-Forwarded-For expr=%{REMOTE_ADDR}
  RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}

  # /socket - WebSocket upgrade to soju over its Unix socket
  RewriteEngine On
  RewriteCond %{HTTP:Upgrade} =websocket [NC]
  RewriteRule ^/socket$ "unix:/run/soju/http.sock|ws://localhost/socket" [P,L]

  # /socket - plain HTTP fallback (non-websocket requests to the same path)
  ProxyPass /socket "unix:/run/soju/http.sock|http://localhost/socket" timeout=600
  ProxyPassReverse /socket "unix:/run/soju/http.sock|http://localhost/socket"

  # /uploads
  ProxyPass /uploads "unix:/run/soju/http.sock|http://localhost/uploads"
  ProxyPassReverse /uploads "unix:/run/soju/http.sock|http://localhost/uploads"
  LimitRequestBody 0

  <Directory /srv/gamja/>
    Options -Indexes +FollowSymLinks
    AllowOverride None
    Require all granted
  </Directory>
</VirtualHost>
```
All the rest of http requests will be served from static files in the `/srv/gamja` directory
(you can just copy the gamja `dist/` production files there).

Once you have the above configuration, you can run `sudo certbot --apache -d chat.example.com`
and it will add a matching `*:443` `VirtualHost` with TLS, a redirect from port 80, and the
standard Let's Encrypt SSL options include.

## irc protocol proxying: no stream-module equivalent

Unlike nginx (which has had a generic [`stream`](https://nginx.org/en/docs/stream/ngx_stream_core_module.html)
module for raw TCP/UDP proxying since 1.9.0), Apache HTTP Server has no built-in module for proxying
arbitrary non-HTTP protocols such as raw TLS-wrapped IRC connections. `mod_proxy` and its variants
(`mod_proxy_http`, `mod_proxy_wstunnel`, `mod_proxy_fcgi`, etc.) are all HTTP/WebSocket/FastCGI-aware;
none of them do plain TCP passthrough with TLS termination the way nginx's `stream` server does.

If you want Apache to also terminate TLS for direct IRC/TLS client connections (not just the web
client), you have two practical options:

1. **Let soju terminate TLS itself for the IRC listener**, independent of Apache, and keep only the
   http/websocket/upload traffic proxied through Apache as shown above. This means soju does need
   its own certificate (you can still use the same Let's Encrypt certificate files; just make sure
   soju can read them and is restarted/reloaded on renewal — e.g. via a certbot deploy hook).

2. **Put a dedicated TCP/TLS proxy in front of soju's IRC unix socket**, such as
   [HAProxy](https://www.haproxy.org/) or [stunnel](https://www.stunnel.org/), running alongside
   Apache. Both support TLS termination plus the PROXY protocol, mirroring what the nginx `stream`
   example does. Apache continues to handle only the http/websocket/upload side; the TCP/TLS proxy
   handles only the IRC side. This keeps the "soju doesn't need to know about certbot" property for
   the IRC listener too.

There is no way to make Apache alone replicate the nginx `stream { ... }` block — if you need that
functionality, use option 2.

## Socket file permissions

The `/run/soju/http.sock` unix socket pseudo-file is created by soju, but needs to be accessible by
Apache. A common solution to that issue is to run soju with the same group Apache is running as
(for example `www-data` on Debian). In that case the unix socket file permissions should be
something like:

```
drwxr-xr-x 2 soju www-data 100 May  1 03:00 /run/soju/
srwxrwxr-x 1 soju www-data 0 May  1 03:00 /run/soju/http.sock
```
A common way to establish that when running soju under debian/ubuntu is to use the `Group=` directive
in the soju .service unit file (or a drop-in):
```
[Service]
Group=www-data
```

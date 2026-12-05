<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# WordPress and MySQL

WordPress is the root component. It reaches its MySQL dependency at
`127.0.0.1:3306`. Caddy exposes WordPress over HTTP.

## Define

Run these commands in a fresh working directory. The passwords are for this
local example only.

```sh
stack map caddy:2 wordpress -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80

stack mount \
  --env WORDPRESS_DB_HOST=127.0.0.1:3306 \
  --env WORDPRESS_DB_NAME=wordpress \
  --env WORDPRESS_DB_USER=root \
  --env WORDPRESS_DB_PASSWORD=wordpress \
  wordpress:7.0.2 wordpress/

stack import \
  --env MYSQL_DATABASE=wordpress \
  --env MYSQL_ROOT_PASSWORD=wordpress \
  mysql:9.7.1 wordpress/mysql

stack ls -r wordpress
```

```text
wordpress                  router     caddy:2
`-- /                      component  wordpress:7.0.2
    `-- /mysql             service    mysql:9.7.1
```

## Deploy

```sh
stack deploy wordpress wordpress.microstacks.local
stack ps -r wordpress.microstacks.local
```

When the vectors are running, open
[wordpress.microstacks.local](http://wordpress.microstacks.local/) and complete
the WordPress setup. Create a post and reload it to check the database
connection.

## Scale

Add a second WordPress vector while leaving MySQL at one instance:

```sh
stack scale wordpress.microstacks.local/
stack snap wordpress.microstacks.local/2
stack ps -r wordpress.microstacks.local
```

## Clean Up

```sh
stack kill -r wordpress.microstacks.local
stack rm -r wordpress
```

if [ -n "$(ls -A /destination)" ]; then echo "the project volume is not empty" >&2; exit 1; fi; chown 10002:10100 /destination

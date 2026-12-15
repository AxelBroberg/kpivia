`common.txt.gz` is derived from `Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt` in [SecLists](https://github.com/danielmiessler/SecLists) (MIT License, Copyright (c) 2018 Daniel Miessler): entries of 8 or more characters, lower-cased, sorted and de-duplicated. Regenerate with:

```sh
curl -fsSL https://raw.githubusercontent.com/danielmiessler/SecLists/master/Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt \
  | LC_ALL=C awk 'length($0)>=8 {print tolower($0)}' | tr -d '\r' | LC_ALL=C sort -u | gzip -9n > common.txt.gz
```

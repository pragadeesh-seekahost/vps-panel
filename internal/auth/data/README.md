# common-passwords.txt.gz

Leaked passwords of 12 to 64 characters, lowercased and de-duplicated, used to
refuse new panel passwords that appear in breach corpora.

Built from SecLists (MIT licence, https://github.com/danielmiessler/SecLists):

- `Passwords/Common-Credentials/xato-net-10-million-passwords-1000000.txt`
- `Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt`

Rebuild: keep printable UTF-8 lines with 12 <= length <= 64, lowercase, sort,
de-duplicate, gzip -9. Shorter passwords are already refused by the length rule.

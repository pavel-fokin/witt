# Shelf: architecture

Shelf is a home library: which books there are, where they stand and who has borrowed them. One family uses it, up to five people.

## Parts

- A server in Go, one process.
- A page in the browser, which works on a phone too.
- The barcode scanner is part of the page, not a separate app.

## Data

Everything is kept in SQLite, in one file. One family does not need a separate database server.

A book is an edition: two editions of one novel have different records. Copies of one edition differ by their place on the shelf.

Covers are next to the database, in the `covers` folder. The database has only the file name.

## Limits

- Database size: at most 10 GB.
- Covers folder size: at most 10 GB.
- One cover: at most 2 MB, larger ones are scaled down on upload.
- Books: we expect 20 thousand.

## Book details

The server asks Open Library by ISBN. If nothing is found there, the person fills in the card themselves. The answers are saved to avoid asking twice.

Old books without an ISBN are added by hand. About a third of the books are like this.

## Who has the book

A loan record: the book, a name, a date. The name is just text, not an account. After two months Shelf gives a reminder to return the book.

## Signing in

One shared password for the family. Accounts were discussed and put off: nobody asked for separate permissions.

## Errors

The server writes them to the log and shows a short text on the page. There is no separate service for errors.

## Open questions

- How to mark the books that are being read right now?
- Is a printed list needed, just in case?

#shelf #architecture

# spend-report

`spend` reads a bank export and says what was spent each month, by category.

    spend -categories categories.csv [-format text|csv|json] export.csv

The report goes to standard output. `samples/*/report.txt`,
`samples/*/report.csv`, and `samples/*/report.json` are the reference for how
each format looks. The default format is `text`. A CSV report has only the
category rows, without totals or skipped rows. In text, the "All months"
section of `samples/refunds/report.txt` adds up every month by category.

## The export

A CSV file with a header and three columns: `Date,Description,Amount`.

- A date is `YYYY-MM-DD`. An amount is an optional minus sign, digits, and
  optionally a point with one or two digits. Spaces around a value are ignored.
- A negative amount is money spent. A positive one is money coming in.
- A row that cannot be read is skipped, never guessed at. The text and JSON
  reports give the line and reason for each skipped row.

## Categories

A CSV file with a header and two columns: `Match,Category`. The categories file
must be UTF-8. A transaction is in the category of the first rule whose match
appears anywhere in its description, in upper or lower case. One that no rule
matches is in `Other`.

- Transactions in the category `Income` are not spending and are left out.
- Money coming in to any other category is a refund. It lowers that category in
  the month it arrives, which can take it to zero or below.

## The report

- Months run from the oldest to the newest. One with no spending or refund is
  left out.
- In a month, the category with the largest amount comes first, and equal
  amounts go by name. Any category with a transaction is listed, even at 0.00.
- When there is more than one month, the text report ends with an "All months"
  section that adds them all up, after any skipped rows.
- Amounts are exact, with two digits after the point.
- In text, a category's name fills 20 characters and its amount is aligned to
  the right in 12.

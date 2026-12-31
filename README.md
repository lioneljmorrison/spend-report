# spend-report

`spend` reads a bank export and says what was spent each month, by category.

    spend -categories categories.csv [-format text|csv|json] export.csv

The report goes to standard output. `samples/` holds exports with the reports
they must give; they are the reference for how a report looks.

## The export

A CSV file with a header and three columns: `Date,Description,Amount`.

- A date is `YYYY-MM-DD`. An amount is an optional minus sign, digits, and
  optionally a point with one or two digits. Spaces around a value are ignored.
- A negative amount is money spent. A positive one is money coming in.
- A row that cannot be read is skipped, never guessed at, and the text and JSON
  reports list each skipped row's line and reason; the CSV report omits them.

## Categories

A CSV file with a header and two columns: `Match,Category`. A transaction is in
the category of the first rule whose match appears anywhere in its description,
in upper or lower case. One that no rule matches is in `Other`.

- Transactions in the category `Income` are not spending and are left out.
- Money coming in to any other category is a refund. It lowers that category in
  the month it arrives, which can take it to zero or below.

## The report

- Months run from the oldest to the newest. One with no spending or refund is
  left out.
- In a month, the category with the largest amount comes first, and equal
  amounts go by name. Any category with a transaction is listed, even at 0.00.
- When there is more than one month, the text report ends with a section that
  adds them all up.
- Amounts are exact, with two digits after the point.
- In text, a category's name fills 20 characters and its amount is aligned to
  the right in 12.

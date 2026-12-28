# Backup and restore

A disk can fail and a laptop can be lost. Keep a copy of your backups on another device.

## Create a backup

Open **Backup & restore** and choose **Create backup**, then **Download** to save a copy elsewhere. The file is complete: records, settings, numbering and logos.

From a terminal, `fastinvoice backup` writes to the backup folder and `fastinvoice backup /path/to/file.zip` to a new file. Both work while FastInvoice is running.

A backup is not encrypted. Anyone who has the file can read your records.

## Automatic backups

Choose a daily or weekly schedule on the same page. FastInvoice creates these backups **only while it is running**; a backup that is due is made soon after the next start. They stay in the `backups` folder on the same computer. When the number of automatic backups exceeds the limit you set, the oldest automatic ones are deleted. Backups you create yourself are never deleted.

## Restore

1. Open **Backup & restore**.
2. Choose **Restore** next to a stored backup, or **Restore backup** to select a file.
3. Review the business name, date and record counts.
4. Choose **Replace workspace**.

Restoring replaces **all** current records and settings; it does not merge. FastInvoice first saves a backup of the current workspace. If that fails, or if any part of the restore fails, nothing changes.

AI & MCP permissions and the backup history belong to the installation and are not replaced.

On a new computer, install FastInvoice and choose **Restore a backup** on the first setup screen. Review the selected file and confirm the replacement.

## Export and import

**Export application data** writes a readable JSON file with every business record. Import it on the same page; importing also replaces the whole workspace. Amounts are in cents or the smallest unit of the currency, and fields that end in `_micro` are multiplied by 1,000,000.

Lists and reports can be exported as CSV for a spreadsheet. A CSV file cannot be imported.

## How a file is checked

A selected file is unpacked to a private folder and never touches the workspace before you confirm. FastInvoice checks:

- the format, the version and the checksum
- that the database has exactly the structure this program creates
- the integrity of the database and all references between records
- that the totals of every document match its line items

Backups from older versions are upgraded. A backup from a newer version is refused. Uploads can be up to 256 MB, and unpacked databases up to 1 GB.

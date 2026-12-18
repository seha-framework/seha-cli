@echo off
rem Local SEHA CLI for this PHP project (Windows).
cd /d "%~dp0"
php vendor\seha\core\bin\lode.php %*

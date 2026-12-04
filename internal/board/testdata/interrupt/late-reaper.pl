# Usage: late-reaper.pl READY SECONDS
#
# Starts a helper in the process group of the caller. The helper ignores
# SIGINT, SIGTERM and SIGHUP. This process then leaves the group, writes its
# own process ID to READY, and reaps the helper SECONDS after the helper ends.
# Until then the ended helper is still a process of the group.
use strict;
use warnings;

$SIG{$_} = 'IGNORE' for qw(INT TERM HUP);
my $helper = fork // die "fork: $!";
exec 'sleep', '60' unless $helper;
setpgrp(0, 0);
open my $ready, '>', $ARGV[0] or die "$ARGV[0]: $!";
print $ready $$;
close $ready;
select(undef, undef, undef, 0.05) while `ps -o stat= -p $helper` !~ /^\s*Z/;
sleep $ARGV[1];
waitpid $helper, 0;

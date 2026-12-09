<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        $this->mergeDuplicateSubscriptions();

        Schema::table('blogs', function (Blueprint $table): void {
            $table->timestamp('baselined_at')->nullable();
            $table->string('locale', 5)->default('pt-BR');
            $table->unique(['feed_url', 'notify_email']);
        });
        DB::table('blogs')->update(['baselined_at' => DB::raw('created_at')]);

        Schema::table('blog_posts', function (Blueprint $table): void {
            $table->text('notification_error')->nullable();
        });
    }

    public function down(): void
    {
        Schema::table('blog_posts', function (Blueprint $table): void {
            $table->dropColumn('notification_error');
        });
        Schema::table('blogs', function (Blueprint $table): void {
            $table->dropUnique(['feed_url', 'notify_email']);
            $table->dropColumn(['baselined_at', 'locale']);
        });
    }

    /**
     * Older releases checked for an existing subscription without a unique index, so concurrent
     * requests could store the same feed/recipient pair twice. Keep the oldest row of each pair
     * and move the other rows' archive into it, so the unique index can be created and no
     * archived article is announced again.
     */
    public function mergeDuplicateSubscriptions(): void
    {
        DB::transaction(function (): void {
            $groups = DB::table('blogs')
                ->select('feed_url', 'notify_email')
                ->selectRaw('MIN(id) AS keeper_id, MAX(is_active) AS any_active')
                ->groupBy('feed_url', 'notify_email')
                ->havingRaw('COUNT(*) > 1')
                ->get();

            foreach ($groups as $group) {
                $keeperId = (int) $group->keeper_id;
                $duplicateIds = DB::table('blogs')
                    ->where('feed_url', $group->feed_url)
                    ->where('notify_email', $group->notify_email)
                    ->where('id', '!=', $keeperId)
                    ->pluck('id');

                foreach ($duplicateIds as $duplicateId) {
                    // Keep the delivery marker when the same article was archived twice.
                    $delivered = DB::table('blog_posts')
                        ->where('blog_id', $duplicateId)
                        ->whereNotNull('notified_at')
                        ->pluck('notified_at', 'guid');
                    foreach ($delivered as $guid => $notifiedAt) {
                        DB::table('blog_posts')
                            ->where('blog_id', $keeperId)
                            ->where('guid', $guid)
                            ->whereNull('notified_at')
                            ->update(['notified_at' => $notifiedAt]);
                    }

                    DB::table('blog_posts')
                        ->where('blog_id', $duplicateId)
                        ->whereNotIn('guid', DB::table('blog_posts')->select('guid')->where('blog_id', $keeperId))
                        ->update(['blog_id' => $keeperId]);
                }

                DB::table('blog_posts')->whereIn('blog_id', $duplicateIds)->delete();
                DB::table('blogs')->whereIn('id', $duplicateIds)->delete();
                DB::table('blogs')->where('id', $keeperId)->update(['is_active' => (bool) $group->any_active]);
            }
        });
    }
};

<?php

namespace App\Http\Controllers;

use App\Http\Requests\SendMailTestRequest;
use App\Http\Requests\UpdateMailSettingsRequest;
use App\Jobs\SendMailTest;
use App\Models\MailSetting;
use App\Services\TransactionalQueue;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;
use Throwable;

class MailSettingsController extends Controller
{
    public static function available(Request $request): bool
    {
        return $request->user()?->is_owner === true;
    }

    public function update(UpdateMailSettingsRequest $request): RedirectResponse
    {
        MailSetting::query()->updateOrCreate(['id' => 1], $request->validated());

        return back()->with('success', 'mail.saved');
    }

    public function test(SendMailTestRequest $request): RedirectResponse
    {
        if (! MailSetting::query()->exists()) {
            return back()->withErrors(['recipient' => 'mail.setup_required'], 'mailTest');
        }
        $resultId = (string) Str::uuid();
        try {
            TransactionalQueue::ensureSharesConnection(DB::connection());
            DB::transaction(function () use ($request, $resultId): void {
                DB::table('mail_test_results')->insert(['id' => $resultId, 'status' => 'pending', 'created_at' => now(), 'updated_at' => now()]);
                SendMailTest::dispatch($request->validated('recipient'), $resultId, $request->validated('locale') ?? 'en')->onConnection('database');
            });
        } catch (Throwable) {
            return back()->withErrors(['recipient' => 'mail.queue_error'], 'mailTest');
        }

        return back()->with('mail_test_id', $resultId);
    }

    public function status(Request $request, string $id): JsonResponse
    {
        abort_unless(self::available($request), 403);
        $status = DB::table('mail_test_results')->where('id', $id)->value('status');
        abort_if($status === null, 404);

        return response()->json(['status' => $status]);
    }
}

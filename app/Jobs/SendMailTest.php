<?php

namespace App\Jobs;

use App\Services\MailSettings;
use Illuminate\Contracts\Queue\ShouldBeEncrypted;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use RuntimeException;
use Throwable;

class SendMailTest implements ShouldBeEncrypted, ShouldQueue
{
    use Queueable;

    public int $tries = 3;

    public int $backoff = 60;

    public string $locale = 'en';

    public ?string $resultId = null;

    public function __construct(public string $recipient, string $resultId, string $locale = 'en')
    {
        $this->resultId = $resultId;
        $this->locale = $locale;
    }

    public function handle(MailSettings $settings): void
    {
        // A retry after the result was recorded must not send the message again.
        if (isset($this->resultId) && DB::table('mail_test_results')->where('id', $this->resultId)->value('status') === 'sent') {
            return;
        }

        try {
            $settings->sendTest($this->recipient, $this->locale);
            if (isset($this->resultId)) {
                DB::table('mail_test_results')->where('id', $this->resultId)->update(['status' => 'sent', 'updated_at' => now()]);
            }
        } catch (Throwable) {
            throw new RuntimeException('Falha ao enviar o e-mail de teste. Verifique a configuração do serviço.');
        }
    }

    public function failed(?Throwable $exception): void
    {
        if (isset($this->resultId)) {
            DB::table('mail_test_results')->where('id', $this->resultId)->update(['status' => 'failed', 'updated_at' => now()]);
        }
    }
}

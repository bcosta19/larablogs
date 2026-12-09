<?php

namespace App\Http\Requests;

use App\Http\Controllers\MailSettingsController;
use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\Attributes\ErrorBag;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

#[ErrorBag('mailTest')]
class SendMailTestRequest extends FormRequest
{
    public function authorize(): bool
    {
        return MailSettingsController::available($this);
    }

    /**
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'recipient' => ['required', 'email', 'max:255'],
            'locale' => ['nullable', Rule::in(['pt-BR', 'en', 'es', 'fr', 'de'])],
        ];
    }

    /**
     * The UI translates these keys in every locale.
     *
     * @return array<string, string>
     */
    public function messages(): array
    {
        return [
            'recipient.required' => 'mail.invalid_recipient',
            'recipient.email' => 'mail.invalid_recipient',
            'recipient.max' => 'mail.invalid_recipient',
        ];
    }
}

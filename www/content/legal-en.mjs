// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Legal pages, English (#193). Draft text for lawyer review.
// Body format: a string, or an array of strings. A string starting with "- " is a list item (consecutive items
// form one list). An object { table: { head: [...], rows: [[...]] } } renders a table.
// {{company.x}} / {{legal.x}} tokens are filled from config.mjs; unfilled [BRACKET] values are highlighted.
export default {
  draft: 'Draft, pending legal review. This text is not final and is not legal advice.',
  fallbackNote: 'This legal text is available in English and Swedish only. The English version is shown.',
  privacy: {
    title: 'Privacy policy',
    sections: [
      ['Who is responsible', [
        'The controller for personal data processed through this website and in our contact with you is {{company.legalName}}, organisation number {{company.orgNumber}}, {{company.address}} ("we"). Contact: {{company.email}}. Privacy questions and requests: {{company.privacyEmail}}.',
        'Last updated: {{legal.effectiveDate}}.',
      ]],
      ['Self-hosted software is different', 'Kpivia is software that you run yourself. When you operate it, you are the controller of the data in your instance and we do not receive that data. This policy covers only our website and our own communication with you. If we later process your data on your behalf (for example hosted Cloud or support with access to your instance), our data processing agreement applies to that processing.'],
      ['What we process and why', [
        { table: { head: ['Purpose', 'Data', 'Legal basis (GDPR)', 'Retention'], rows: [
          ['Visitor statistics (aggregate, no cookies)', 'Page address, referrer, browser type, country-level location, processed by Cloudflare Web Analytics', 'Legitimate interest, art. 6(1)(f): understanding how the website is used', 'Kept by Cloudflare as aggregate statistics according to its settings; we receive no individual-level data'],
          ['Website hosting and security', 'IP address and request data in server logs at our hosting provider (GitHub Pages)', 'Legitimate interest, art. 6(1)(f): operating and securing the website', 'According to the provider\'s own terms'],
          ['Answering your messages', 'Name, email address and the content of your message', 'Legitimate interest, art. 6(1)(f), or steps before a contract, art. 6(1)(b)', 'As long as the conversation needs it, at most 24 months after the last message'],
          ['Customer relationship (when plans are sold)', 'Contact person, company, licence and invoice details, support correspondence', 'Contract, art. 6(1)(b); accounting law, art. 6(1)(c); legitimate interest for support', 'Contract term plus the legal retention period for accounting records (currently seven years in Sweden)'],
        ] } },
        'We do not use advertising trackers, do not build visitor profiles and do not sell personal data. The contact form on this website is a preview and sends nothing; contact us by email.',
      ]],
      ['Who receives data', [
        'We use the following service providers (processors) and no others for the website:',
        '- Cloudflare, Inc.: Web Analytics and email routing for {{company.email}}.',
        '- GitHub, Inc. (Microsoft): hosting of this website on GitHub Pages.',
        '- The mailbox provider that receives email sent to us: [MAILBOX PROVIDER TO BE CONFIRMED].',
        'The full list for commercial services is in our sub-processor list, part of the data processing agreement.',
      ]],
      ['Transfers outside the EU/EEA', 'Cloudflare and GitHub are US companies and may process data in the United States. Such transfers rely on the EU-US Data Privacy Framework where the provider is certified, or otherwise on the EU Commission\'s standard contractual clauses.'],
      ['Your rights', [
        'You may ask us for access to your data, rectification, erasure, restriction of processing and data portability, and you may object to processing based on legitimate interest. Write to {{company.privacyEmail}}. We answer within one month.',
        'You may complain to the Swedish Authority for Privacy Protection (IMY, imy.se). Providing personal data to us is voluntary, but we cannot answer you without your contact details.',
      ]],
      ['Changes', 'We will publish changes on this page and update the date above. Material changes that affect customers are also announced by email.'],
    ],
  },
  cookies: {
    title: 'Cookie notice',
    sections: [
      ['Summary', 'This website sets no cookies and does not store information in your browser (no cookies, local storage or similar). We therefore show no cookie banner.'],
      ['Visitor statistics', 'We use Cloudflare Web Analytics. According to Cloudflare it does not use cookies or local storage and does not track individuals across sites. It loads a small script from static.cloudflareinsights.com that reports the page address, referrer, browser data and country-level location to Cloudflare. We rely on legitimate interest for this; see the privacy policy. Whether this requires consent under the Swedish Electronic Communications Act is part of the pending legal review. If the review concludes that it does, we will switch the statistics off until you consent.'],
      ['Fonts and embeds', 'The website loads no third-party fonts, maps, videos or social media widgets.'],
      ['If this changes', 'Analytics or any other non-essential storage on your device will only be added after you give consent, and this page will list each one with its purpose and lifetime.'],
      ['The Kpivia product', 'The product you run yourself uses only the cookies it needs to keep you signed in. They are described in the product documentation, and you control them as the operator.'],
    ],
  },
  terms: {
    title: 'Website terms',
    sections: [
      ['Who we are', 'This website is run by {{company.legalName}}, organisation number {{company.orgNumber}}, {{company.address}}. Contact: {{company.email}}. Terms apply from {{legal.effectiveDate}}.'],
      ['Information only', 'Content describes a product in development and is not an offer. Features, plans and prices may change. Items marked planned are not built yet and no delivery date is promised. Comparisons with other products are limited to facts that we could point to a public source for, on the date shown; check the sources before deciding.'],
      ['Software licence', 'The Community edition is licensed under AGPL-3.0-only; see the repository. Business and Enterprise editions are licensed under the Commercial License, which is published on this website. If the two conflict for a given copy of the software, the licence you accepted for that copy applies.'],
      ['Acceptable use', [
        'You may browse this website and link to it. You must not:',
        '- attack, overload or probe the website or its infrastructure;',
        '- scrape it at a rate that disturbs other visitors;',
        '- use it to send unlawful or misleading content.',
        'To report a vulnerability, follow the security policy in the repository or write to {{company.securityEmail}}.',
      ]],
      ['Content and intellectual property', 'Text, design and screenshots on this website belong to {{company.legalName}} unless stated otherwise, and may not be copied except for quoting with a link. The source code is covered by its licence, not by this clause. Product and company names are covered by the trademark policy.'],
      ['Third-party links', 'Links to other sites are provided for convenience. We are not responsible for their content or privacy practices.'],
      ['Liability', 'The website is provided as is. The software is provided under its licence; the Community edition under sections 15 and 16 of the AGPL-3.0 (no warranty, no liability). Nothing in these terms limits liability that cannot be limited by law, including for intent or gross negligence, or any mandatory consumer right.'],
      ['Governing law and disputes', 'These terms are governed by {{legal.governingLaw}}. Disputes are resolved by {{legal.court}}, subject to mandatory rules that give consumers the right to sue in their home country. Consumers may also use the EU online dispute resolution platform and the Swedish National Board for Consumer Disputes (ARN).'],
    ],
  },
  license: {
    title: 'Commercial License and EULA',
    sections: [
      ['Scope and status', [
        'This Commercial License and End User License Agreement ("Agreement") is between {{company.legalName}}, organisation number {{company.orgNumber}} ("Licensor") and the organisation that orders a Business or Enterprise edition ("Customer"). Version dated {{legal.effectiveDate}}.',
        'It covers the files and features in the directory marked as commercial in the Kpivia repository and the licence-keyed features they unlock ("Commercial Software"). The Community edition remains under AGPL-3.0-only and is not covered by this Agreement.',
        'This text is a draft. The Agreement becomes binding only for an order that names it, and an order form can override any clause.',
      ]],
      ['Licence grant', [
        'Subject to payment and these terms, the Licensor grants the Customer a non-exclusive, non-transferable, non-sublicensable licence for the subscription term to install and run the Commercial Software on infrastructure the Customer controls, for the Customer\'s and its affiliates\' internal business purposes, up to the number of licensed seats and instances in the order.',
        'Licence keys are signed files that unlock features offline. The software does not contact the Licensor to validate a key. The Customer must not circumvent, copy or share keys beyond the licensed scope.',
      ]],
      ['Restrictions', [
        'Except as the law or the AGPL allows for the Community edition, the Customer must not:',
        '- sublicense, sell, rent or offer the Commercial Software to third parties as a hosted or managed service;',
        '- remove or alter licence checks, notices or keys, or use features beyond the licensed scope;',
        '- use the Commercial Software to build a competing product;',
        '- exceed the licensed seat count; additional seats must be ordered and are invoiced from the date of use.',
      ]],
      ['Seats and viewers', 'A seat is a named user account that can sign in. Viewer seats may be counted at the reduced rate stated in the order. Seat counts are checked locally by the software and are reported to the Licensor only if the Customer chooses to send them, for example at renewal.'],
      ['Fees and payment', 'Fees, currency and billing period are stated in the order. Unless the order says otherwise, fees are invoiced annually in advance, payable within 30 days, exclusive of VAT and other taxes. Late payment bears interest under the Swedish Interest Act. The Licensor may change prices for a renewal term on 60 days\' written notice.'],
      ['Term and termination', [
        'The subscription runs for the term in the order and renews for the same period unless either party gives notice 60 days before the end. Either party may terminate for the other\'s material breach that is not remedied within 30 days after written notice.',
        'On expiry or termination the licence ends and the Customer must stop using the Commercial Software features. Data in the Customer\'s instance stays with the Customer; the Community edition features keep working.',
      ]],
      ['Support and updates', 'During the term the Customer receives updates and support as described in the support and SLA policy.'],
      ['Open-source components', 'The Commercial Software includes third-party components under their own licences, listed in THIRD_PARTY_NOTICES in the repository. Those licences apply to those components and are not restricted by this Agreement.'],
      ['Ownership', 'The Licensor and its licensors keep all rights, title and interest in the software, documentation and trademarks. The Customer keeps all rights in its data. Feedback may be used by the Licensor without obligation.'],
      ['Warranty', 'The Licensor warrants that the Commercial Software will materially conform to its documentation during the term. The Customer\'s remedy is correction, replacement or, if that fails within a reasonable time, a refund of prepaid fees for the unused term. Otherwise the software is provided as is, without warranties of fitness for a particular purpose or uninterrupted, error-free operation, to the extent the law allows.'],
      ['IP indemnity', 'The Licensor will defend the Customer against a third-party claim that the unmodified Commercial Software infringes a European patent or a copyright, and pay the costs and damages finally awarded, if the Customer promptly notifies the Licensor, gives control of the defence and reasonable help. This does not apply to combinations, modifications or use outside the Agreement. [LAWYER TO CONFIRM SCOPE OF THIS CLAUSE]'],
      ['Limitation of liability', 'Each party\'s total liability under this Agreement per contract year is limited to {{legal.liabilityCap}}. Neither party is liable for loss of profit, revenue or data, or indirect or consequential loss, to the extent the law allows. Nothing limits liability for intent or gross negligence, personal injury or any liability that cannot be limited by law. The Customer remains responsible for backups and for the lawful use of its own data.'],
      ['Confidentiality', 'Each party keeps the other\'s non-public information confidential, uses it only for this Agreement and returns or deletes it on request, except where the law requires disclosure. The obligation lasts for the term and three years after.'],
      ['Personal data', 'The Customer is the controller of data in its self-hosted instance and the Licensor does not receive it. Where the Licensor processes personal data for the Customer (for example support with access to an instance, or hosted Cloud), the data processing agreement applies.'],
      ['Export and compliance', 'The software contains cryptography. The Customer is responsible for complying with export, sanctions and import rules that apply to its use.'],
      ['Assignment, changes, law', 'Neither party may assign the Agreement without the other\'s consent, except to a successor of its whole business. Changes must be in writing and signed, or accepted in the order process. {{legal.governingLaw}} applies and disputes go to {{legal.court}}. [LAWYER TO CONFIRM FORUM, ARBITRATION OR COURT]'],
    ],
  },
  support: {
    title: 'Support and SLA policy',
    sections: [
      ['Who gets support', [
        '- Community edition: community support through the public issue tracker and discussions, on a best-effort basis with no response time.',
        '- Business and Enterprise: email support for the licensed instances, as described here, while the subscription is active.',
        'This is a draft policy. The order form states the support level; the targets below are proposed and not yet committed.',
      ]],
      ['How to reach us', 'Email {{company.email}} from an address registered by the Customer, with the Kpivia version, a description of the problem and, where relevant, logs with secrets and personal data removed. Support hours: {{legal.supportHours}}. Security vulnerabilities go to {{company.securityEmail}} instead; see the security policy.'],
      ['Severity levels', [
        '- Severity 1, critical: production instance is unusable or data is at risk, with no workaround.',
        '- Severity 2, major: an important feature is impaired or a workaround is burdensome.',
        '- Severity 3, other: questions, minor defects and feature requests.',
      ]],
      ['Response targets', [
        'Targets are for the first human response within support hours, not for a fix. They are goals, not guarantees, until an order states them as a service commitment.',
        { table: { head: ['Severity', 'Business', 'Enterprise'], rows: [
          ['1, critical', '{{legal.sla.s1b}}', '{{legal.sla.s1e}}'],
          ['2, major', '{{legal.sla.s2b}}', '{{legal.sla.s2e}}'],
          ['3, other', '{{legal.sla.s3b}}', '{{legal.sla.s3e}}'],
        ] } },
      ]],
      ['Service credits', 'Because the software runs on the Customer\'s own infrastructure, there is no uptime commitment for it and no service credits. If a hosted Cloud service is offered later, its availability target and credits will be published here before it is sold.'],
      ['Updates and supported versions', 'Releases are published in the repository. Security fixes go to the latest release and, for Enterprise, to the previous minor release for 12 months [PERIOD TO BE CONFIRMED]. Support is given for supported versions only; we may ask you to upgrade before we investigate.'],
      ['Not covered', [
        '- problems caused by the Customer\'s infrastructure, database, network or third-party systems;',
        '- modified code or unsupported configurations;',
        '- training, consulting and custom development, which can be ordered separately.',
      ]],
      ['Access to your instance', 'We do not access your instance unless you invite us, for a defined purpose and period. Any access to personal data is covered by the data processing agreement.'],
    ],
  },
  dpa: {
    title: 'Data processing agreement',
    sections: [
      ['When this applies', [
        'This data processing agreement ("DPA") supplements the Commercial License when {{company.legalName}} ("Processor") processes personal data on behalf of the Customer ("Controller") under GDPR art. 28. Version dated {{legal.effectiveDate}}.',
        'Kpivia is self-hosted: the Processor does not receive the data in your instance. The DPA therefore applies only to services where it does, such as support with access you grant, or a hosted Cloud service if one is offered.',
      ]],
      ['Subject matter, duration, nature and purpose', 'The Processor processes personal data only to provide the support or hosted service ordered, for the duration of that service, and as documented in the instructions below.'],
      ['Categories of data and data subjects', 'Data subjects: the Controller\'s users, and individuals whose data is in the Controller\'s connected data sources. Data: account and contact details, usage and audit data, and any personal data contained in the data sources, dashboards and exports that the Processor can reach while providing the service. The Controller is responsible for not sending special-category data unless the order says so.'],
      ['Processor obligations', [
        'The Processor will:',
        '- process personal data only on the Controller\'s documented instructions, which are this DPA and the order, unless the law requires otherwise (and then inform the Controller where allowed);',
        '- ensure that persons with access are bound by confidentiality;',
        '- apply the technical and organisational measures below;',
        '- assist the Controller with data subject requests, security, breach notification, impact assessments and prior consultation, taking into account the nature of the processing;',
        '- notify the Controller without undue delay, and within 48 hours where possible, after becoming aware of a personal data breach;',
        '- at the end of the service delete or return personal data at the Controller\'s choice, unless the law requires storage;',
        '- provide the information needed to show compliance, and allow and contribute to audits (see below).',
      ]],
      ['Security measures', 'Access limited to named staff and logged; encryption in transit and for stored credentials; separation of customer data; vulnerability management and dependency scanning; backups where hosted; incident response procedure. A fuller description of controls is in the compliance pack in the repository. [TOMS ANNEX TO BE COMPLETED BEFORE ANY HOSTED OFFER]'],
      ['Sub-processors', [
        'The Controller gives general authorisation to use the sub-processors listed below. The Processor imposes the same data protection obligations on them and remains responsible for them. The Processor will announce a new or replaced sub-processor at least 30 days in advance by email to the Controller\'s contact; the Controller may object on reasonable data protection grounds within that time, and if the parties cannot agree, the Controller may terminate the affected service and receive a refund for the unused period.',
        { table: { head: ['Sub-processor', 'Purpose', 'Location', 'Applies to'], rows: [
          ['Cloudflare, Inc.', 'Email routing and delivery for support and sales correspondence; website analytics', 'EU and United States', 'Support by email'],
          ['GitHub, Inc. (Microsoft)', 'Hosting of the website; issue tracker if the Controller reports an issue there', 'United States', 'Website, public issues'],
          ['[HOSTING PROVIDER FOR CLOUD, IF OFFERED]', 'Infrastructure for a hosted Cloud service', '[REGION]', 'Hosted Cloud only, not yet offered'],
          ['[MAILBOX PROVIDER]', 'Mailbox for support email', '[REGION]', 'Support by email'],
        ] } },
        'This list is a draft and will be confirmed against the providers actually used before the first customer order.',
      ]],
      ['International transfers', 'Personal data is processed in the EU/EEA where possible. Transfers to a country without an adequacy decision rely on the EU-US Data Privacy Framework where the recipient is certified, or on the Commission\'s standard contractual clauses (module 2 or 3), which are incorporated into this DPA by reference.'],
      ['Audits', 'The Processor provides the information needed to show compliance on request, and allows an audit by the Controller or an auditor it appoints, no more than once a year (or after a breach), with 30 days\' notice, during business hours, under confidentiality and at the Controller\'s cost.'],
      ['Liability', 'Liability under this DPA follows the limitation in the Commercial License. Nothing limits the rights of data subjects.'],
      ['Order of precedence, law', 'If this DPA conflicts with the Commercial License on the processing of personal data, the DPA applies. {{legal.governingLaw}} applies, and disputes are handled as stated in the Commercial License.'],
    ],
  },
  refund: {
    title: 'Refund policy',
    sections: [
      ['Community edition', 'The Community edition is free; there is nothing to refund.'],
      ['Business customers', 'If you buy a Business or Enterprise subscription for the first time and it does not suit you, tell us within {{legal.refundDays}} days of the order date and we will refund the fees you paid for that first term, and end the subscription. [PROPOSED TERM, TO BE CONFIRMED] You may try the software without a commercial licence first, using the Community edition and the demo.'],
      ['Renewals and mid-term cancellation', 'Renewals are not refundable once the new term has started, so cancel before the notice date stated in the Commercial License. If you cancel mid-term, the subscription runs to the end of the paid term and fees for the unused part are not refunded, except where we are in material breach or the warranty remedy in the Commercial License applies.'],
      ['Consumers', 'The Commercial License is meant for business customers. If you are nonetheless a consumer in the EU, you have a statutory right to withdraw from a distance purchase within {{legal.consumerWithdrawalDays}} days without giving a reason. For digital content that is delivered immediately, the right is lost once you have asked us to start and confirmed that you lose it. Mandatory consumer rights are not limited by anything here.'],
      ['How to request a refund', 'Email {{company.email}} with the order number. Approved refunds are paid to the original payment method within 14 days. Invoiced amounts are credited or repaid to the invoiced account.'],
      ['Taxes and fees', 'Refunds include VAT paid on the refunded fees. Third-party payment charges are refunded only where the law requires.'],
    ],
  },
  imprint: {
    title: 'Company details',
    sections: [
      ['Provider', 'Legal name: {{company.legalName}}. Organisation number: {{company.orgNumber}}. VAT number: {{company.vatNumber}}. Postal address: {{company.address}}.'],
      ['Contact', 'Email: {{company.email}}. Security reports: {{company.securityEmail}}. Privacy requests: {{company.privacyEmail}}.'],
      ['Legal documents', 'Our privacy policy, cookie notice, website terms, Commercial License, support and SLA policy, data processing agreement, refund policy, accessibility statement and trademark policy are linked in the footer of every page.'],
      ['Status', 'These details are required for a commercial website under the Swedish E-commerce Act. Fields shown highlighted in brackets have not been filled in yet.'],
    ],
  },
  accessibility: {
    title: 'Accessibility statement',
    sections: [
      ['Our aim', 'We aim for WCAG 2.2 level AA on this website and in the product. The site uses semantic HTML, keyboard-operable navigation, visible focus, sufficient contrast and respects your light or dark setting and your reduced-motion setting. The product has automated accessibility tests (axe) for its screens.'],
      ['Legal status', 'The European Accessibility Act applies to some consumer services from June 2025, and micro-enterprises providing services are exempt. We publish this statement voluntarily; whether any part applies to us is part of the pending legal review.'],
      ['Known limits', 'No formal audit has been done. Some screenshots may lack full text alternatives, and data-heavy charts are harder to use with a screen reader than tables. The machine-translated German, French and Dutch pages have not been reviewed by native speakers.'],
      ['Report a problem', 'Email {{company.email}} and describe the page and the problem. We aim to answer within five business days. If we cannot help, you may contact the Swedish Post and Telecom Authority (PTS), which supervises accessibility in Sweden.'],
      ['Statement date', 'Prepared {{legal.effectiveDate}}, based on our own review.'],
    ],
  },
  trademark: {
    title: 'Trademark policy',
    sections: [
      ['Status', 'Kpivia is a working name. It has not been registered as a trademark, and a registry clearance search has not been completed. The name and logo may change. Trademark rights, registered or not, belong to {{company.legalName}}.'],
      ['What you may do', [
        '- say that you use, run or integrate Kpivia, and link to this site;',
        '- write about, review or compare Kpivia, using the name accurately;',
        '- name a compatible plugin or integration "for Kpivia" or "works with Kpivia".',
      ]],
      ['What you may not do', [
        '- suggest that your product, service or company is made, endorsed or sponsored by the project or by us;',
        '- use the name or logo in your own product, company, domain or social media name, or in a way that could be confused with ours;',
        '- use the logo without permission.',
      ]],
      ['Modified versions', 'The AGPL gives you the right to modify the code. If you distribute a modified version or offer it as a service, call it by a different name and remove our logo, so that users are not misled about its origin. Unmodified redistribution may keep the name.'],
      ['Commercial editions', 'Business and Enterprise are licensed under the Commercial License. Reselling, hosting for others or white-labelling requires a separate written agreement.'],
      ['Reporting misuse', 'Write to {{company.email}} with a link or screenshot. We would rather fix a misunderstanding than start a dispute.'],
    ],
  },
};
